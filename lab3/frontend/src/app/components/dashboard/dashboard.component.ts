import { Component, OnInit, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { AuthService, User } from '../../services/auth.service';
import { GradesService, Grade } from '../../services/grades.service';
import { UsersService } from '../../services/users.service';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="dashboard">
      <header class="header">
        <div class="header-content">
          <h1>🎓 Система обліку успішності</h1>
          <div class="user-info">
            <span>{{ currentUser?.name }} ({{ getRoleLabel(currentUser?.role) }})</span>
            <button (click)="logout()" class="btn-logout">Вихід</button>
          </div>
        </div>
      </header>

      <div class="container">
        <div class="tabs">
          <button [class.active]="activeTab === 'grades'" (click)="switchTab('grades')">
            📊 Оцінки
          </button>
          <button 
            *ngIf="currentUser?.role === 'teacher' || currentUser?.role === 'admin'" 
            [class.active]="activeTab === 'create'" 
            (click)="switchTab('create')">
            ➕ Додати оцінку
          </button>
          <button 
            *ngIf="currentUser?.role === 'teacher' || currentUser?.role === 'admin'" 
            [class.active]="activeTab === 'compare'" 
            (click)="switchTab('compare')">
            ⚡ REST vs Event
          </button>
          <button 
            *ngIf="currentUser?.role === 'admin'" 
            [class.active]="activeTab === 'users'" 
            (click)="switchTab('users')">
            👥 Користувачі
          </button>
        </div>

        <!-- Grades Tab -->
        <div *ngIf="activeTab === 'grades'" class="content">
          <div class="tab-header">
            <h2>Мої оцінки</h2>
            <div class="api-switcher">
              <span class="switcher-label">API:</span>
              <label class="radio-option">
                <input type="radio" name="apiType" value="rest" [(ngModel)]="apiType" (change)="onApiTypeChange()">
                <span>REST (синхронний)</span>
              </label>
              <label class="radio-option">
                <input type="radio" name="apiType" value="event" [(ngModel)]="apiType" (change)="onApiTypeChange()">
                <span>Event (асинхронний)</span>
              </label>
            </div>
          </div>
          <div *ngIf="loading" class="loading">Завантаження...</div>
          
          <div *ngIf="!loading && grades.length === 0" class="empty">
            Оцінок поки немає
          </div>

          <div *ngIf="!loading && stats" class="stats-card">
            <h3>Статистика</h3>
            <div class="stats-grid">
              <div class="stat">
                <span class="stat-label">Всього оцінок:</span>
                <span class="stat-value">{{ stats.count }}</span>
              </div>
              <div class="stat">
                <span class="stat-label">Середній бал:</span>
                <span class="stat-value">{{ stats.average.toFixed(2) }}</span>
              </div>
            </div>
          </div>

          <div class="grades-grid">
            <div *ngFor="let grade of grades" class="grade-card">
              <div class="grade-header">
                <h3>{{ grade.subject }}</h3>
                <span class="grade-badge" [class.good]="grade.grade >= 75">
                  {{ grade.grade }}
                </span>
              </div>
              <p><strong>Студент:</strong> {{ grade.student_name }}</p>
              <p><strong>Дата:</strong> {{ formatDate(grade.date) }}</p>
            </div>
          </div>
        </div>

        <!-- Create Grade Tab -->
        <div *ngIf="activeTab === 'create'" class="content">
          <div class="tab-header">
            <h2>Додати нову оцінку</h2>
            <div class="api-switcher">
              <span class="switcher-label">API:</span>
              <label class="radio-option">
                <input type="radio" name="createApiType" value="rest" [(ngModel)]="apiType" (change)="onApiTypeChange()">
                <span>REST (синхронний)</span>
              </label>
              <label class="radio-option">
                <input type="radio" name="createApiType" value="event" [(ngModel)]="apiType" (change)="onApiTypeChange()">
                <span>Event (асинхронний)</span>
              </label>
            </div>
          </div>
          
          <div class="create-form">
            <div class="form-group">
              <label>Студент:</label>
              <select [(ngModel)]="newGrade.student_id" (change)="onStudentSelect()">
                <option value="">Оберіть студента</option>
                <option *ngFor="let student of students" [value]="student.id">
                  {{ student.name }} ({{ student.group }})
                </option>
              </select>
            </div>

            <div class="form-group">
              <label>Предмет:</label>
              <input type="text" [(ngModel)]="newGrade.subject" placeholder="Математика">
            </div>

            <div class="form-group">
              <label>Оцінка (0-100):</label>
              <input type="number" [(ngModel)]="newGrade.grade" min="0" max="100">
            </div>

            <button (click)="createGrade()" class="btn-primary" [disabled]="creating">
              {{ creating ? 'Створення...' : 'Створити оцінку' }}
            </button>
          </div>

          <div *ngIf="createSuccess" class="success">
            Оцінку успішно створено! Час: {{ createTime }}ms
          </div>
          <div *ngIf="createError" class="error">{{ createError }}</div>
        </div>

        <!-- Compare Tab -->
        <div *ngIf="activeTab === 'compare'" class="content">
          <h2>⚡ Порівняння REST vs Event-Driven</h2>
          
          <div class="compare-section">
            <div class="approach-card">
              <h3>🔄 REST підхід (порт 8002)</h3>
              <p>Синхронні HTTP виклики</p>
              <button (click)="testRest()" class="btn-test" [disabled]="testing">
                Тест REST
              </button>
              <div *ngIf="restTime" class="result">
                ⏱️ Час: <strong>{{ restTime }}ms</strong>
              </div>
            </div>

            <div class="approach-card">
              <h3>⚡ Event-Driven (порт 8003)</h3>
              <p>Асинхронні події через брокер</p>
              <button (click)="testEvent()" class="btn-test" [disabled]="testing">
                Тест Event
              </button>
              <div *ngIf="eventTime" class="result">
                ⏱️ Час: <strong>{{ eventTime }}ms</strong>
              </div>
            </div>
          </div>

          <div *ngIf="restTime && eventTime" class="comparison">
            <h3>Результат порівняння:</h3>
            <p>Event-Driven швидший на <strong>{{ ((restTime - eventTime) / restTime * 100).toFixed(1) }}%</strong></p>
            <p class="tip">трасування в Jaeger UI: 
              <a href="http://localhost:16686" target="_blank">http://localhost:16686</a>
            </p>
          </div>
        </div>

        <!-- Users Tab -->
        <div *ngIf="activeTab === 'users'" class="content">
          <h2>👥 Управління користувачами</h2>
          
          <div class="users-grid">
            <div *ngFor="let user of allUsers" class="user-card">
              <h3>{{ user.name }}</h3>
              <p>{{ user.email }}</p>
              <p><span class="badge">{{ getRoleLabel(user.role) }}</span></p>
              <p *ngIf="user.group"><strong>Група:</strong> {{ user.group }}</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .dashboard {
      min-height: 100vh;
      background: #f5f7fa;
    }

    .header {
      background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
      color: white;
      padding: 20px 0;
      box-shadow: 0 2px 10px rgba(0,0,0,0.1);
    }

    .header-content {
      max-width: 1200px;
      margin: 0 auto;
      padding: 0 20px;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }

    .header h1 {
      margin: 0;
      font-size: 1.8rem;
    }

    .user-info {
      display: flex;
      align-items: center;
      gap: 20px;
    }

    .btn-logout {
      padding: 8px 20px;
      background: rgba(255,255,255,0.2);
      border: 2px solid white;
      color: white;
      border-radius: 8px;
      cursor: pointer;
      transition: all 0.3s;
    }

    .btn-logout:hover {
      background: white;
      color: #667eea;
    }

    .container {
      max-width: 1200px;
      margin: 0 auto;
      padding: 40px 20px;
    }

    .tabs {
      display: flex;
      gap: 10px;
      margin-bottom: 30px;
      flex-wrap: wrap;
    }

    .tabs button {
      padding: 12px 24px;
      border: 2px solid #667eea;
      background: white;
      color: #667eea;
      border-radius: 8px;
      cursor: pointer;
      font-size: 16px;
      font-weight: 600;
      transition: all 0.3s;
    }

    .tabs button.active {
      background: #667eea;
      color: white;
    }

    .content {
      background: white;
      border-radius: 16px;
      padding: 30px;
      box-shadow: 0 2px 10px rgba(0,0,0,0.05);
    }

    .tab-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-bottom: 20px;
      padding-bottom: 15px;
      border-bottom: 2px solid #e0e0e0;
    }

    .tab-header h2 {
      margin: 0;
    }

    .api-switcher {
      display: flex;
      align-items: center;
      gap: 15px;
      background: #f8f9fa;
      padding: 10px 20px;
      border-radius: 8px;
      border: 2px solid #e0e0e0;
    }

    .switcher-label {
      font-weight: 600;
      color: #666;
    }

    .radio-option {
      display: flex;
      align-items: center;
      gap: 8px;
      cursor: pointer;
      padding: 5px 10px;
      border-radius: 6px;
      transition: all 0.3s;
    }

    .radio-option:hover {
      background: rgba(102, 126, 234, 0.1);
    }

    .radio-option input[type="radio"] {
      cursor: pointer;
      width: 18px;
      height: 18px;
    }

    .radio-option span {
      font-weight: 500;
      color: #333;
    }

    .radio-option input[type="radio"]:checked + span {
      color: #667eea;
      font-weight: 600;
    }

    h2 {
      margin-top: 0;
      color: #333;
    }

    .grades-grid, .users-grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
      gap: 20px;
      margin-top: 20px;
    }

    .grade-card, .user-card {
      background: #f8f9fa;
      border-radius: 12px;
      padding: 20px;
      border: 2px solid #e0e0e0;
      transition: all 0.3s;
    }

    .grade-card:hover, .user-card:hover {
      border-color: #667eea;
      transform: translateY(-2px);
      box-shadow: 0 4px 12px rgba(102, 126, 234, 0.15);
    }

    .grade-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-bottom: 15px;
    }

    .grade-header h3 {
      margin: 0;
      color: #333;
    }

    .grade-badge {
      background: #ffc107;
      color: white;
      padding: 8px 16px;
      border-radius: 20px;
      font-weight: bold;
      font-size: 1.2rem;
    }

    .grade-badge.good {
      background: #28a745;
    }

    .stats-card {
      background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
      color: white;
      border-radius: 12px;
      padding: 24px;
      margin-bottom: 20px;
    }

    .stats-card h3 {
      margin-top: 0;
      color: white;
    }

    .stats-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
      gap: 20px;
    }

    .stat {
      display: flex;
      flex-direction: column;
      gap: 8px;
    }

    .stat-label {
      font-size: 0.9rem;
      opacity: 0.9;
    }

    .stat-value {
      font-size: 2rem;
      font-weight: bold;
    }

    .create-form {
      max-width: 500px;
    }

    .form-group {
      margin-bottom: 20px;
    }

    .form-group label {
      display: block;
      margin-bottom: 8px;
      color: #333;
      font-weight: 600;
    }

    .form-group input,
    .form-group select {
      width: 100%;
      padding: 12px;
      border: 2px solid #e0e0e0;
      border-radius: 8px;
      font-size: 16px;
      box-sizing: border-box;
    }

    .btn-primary, .btn-test {
      padding: 14px 28px;
      background: #667eea;
      color: white;
      border: none;
      border-radius: 8px;
      font-size: 16px;
      font-weight: 600;
      cursor: pointer;
      transition: background 0.3s;
    }

    .btn-primary:hover, .btn-test:hover {
      background: #5568d3;
    }

    .btn-primary:disabled, .btn-test:disabled {
      background: #ccc;
      cursor: not-allowed;
    }

    .compare-section {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
      gap: 20px;
      margin: 20px 0;
    }

    .approach-card {
      background: #f8f9fa;
      border-radius: 12px;
      padding: 24px;
      text-align: center;
      border: 2px solid #e0e0e0;
    }

    .approach-card h3 {
      margin-top: 0;
      color: #333;
    }

    .result {
      margin-top: 16px;
      font-size: 1.2rem;
      color: #667eea;
    }

    .comparison {
      background: #e8f5e9;
      border: 2px solid #4caf50;
      border-radius: 12px;
      padding: 20px;
      margin-top: 20px;
    }

    .comparison h3 {
      margin-top: 0;
      color: #2e7d32;
    }

    .tip {
      margin-top: 10px;
      font-size: 0.9rem;
    }

    .tip a {
      color: #667eea;
      text-decoration: none;
      font-weight: 600;
    }

    .badge {
      display: inline-block;
      padding: 4px 12px;
      background: #667eea;
      color: white;
      border-radius: 12px;
      font-size: 0.9rem;
    }

    .loading, .empty {
      text-align: center;
      padding: 40px;
      color: #666;
    }

    .success {
      margin-top: 20px;
      padding: 12px;
      background: #d4edda;
      color: #155724;
      border-radius: 8px;
    }

    .error {
      margin-top: 20px;
      padding: 12px;
      background: #f8d7da;
      color: #721c24;
      border-radius: 8px;
    }
  `]
})
export class DashboardComponent implements OnInit {
  currentUser: User | null = null;
  activeTab = 'grades';
  apiType: 'rest' | 'event' = 'rest'; // За замовчуванням REST для демонстрації distributed tracing
  grades: Grade[] = [];
  students: User[] = [];
  allUsers: User[] = [];
  loading = false;
  creating = false;
  testing = false;
  stats: any = null;
  
  newGrade: any = {
    student_id: '',
    subject: '',
    grade: 0,
    teacher_id: 0,
    student_name: ''
  };

  createSuccess = false;
  createError = '';
  createTime = 0;

  restTime = 0;
  eventTime = 0;

  constructor(
    private authService: AuthService,
    private gradesService: GradesService,
    private usersService: UsersService,
    private router: Router,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit(): void {
    // Підписуємося на зміни користувача
    this.authService.currentUser$.subscribe(user => {
      console.log('[Dashboard] User changed:', user);
      this.currentUser = user;
      if (user) {
        this.loadData();
      }
    });

    // Завантажуємо дані одразу якщо користувач вже є
    const user = this.authService.getCurrentUser();
    if (user) {
      console.log('[Dashboard] Initial user load:', user);
      this.currentUser = user;
      this.loadData();
    }
  }

  loadData(): void {
    if (!this.currentUser) return;

    console.log('[Dashboard] Loading data for user:', this.currentUser.name, this.currentUser.role, 'API:', this.apiType);
    this.loading = true;

    // Використовуємо обраний API (REST або Event)
    const getGrades = this.apiType === 'rest' 
      ? this.gradesService.getGradesRest.bind(this.gradesService)
      : this.gradesService.getGradesEvent.bind(this.gradesService);
    
    const getStats = this.apiType === 'rest'
      ? this.gradesService.getStudentStatsRest.bind(this.gradesService)
      : this.gradesService.getStudentStatsEvent.bind(this.gradesService);

    if (this.currentUser.role === 'student') {
      getGrades({ student_id: this.currentUser.id }).subscribe({
        next: (grades) => {
          console.log('[Dashboard] Loaded grades for student:', grades, 'from', this.apiType.toUpperCase(), 'API');
          this.grades = grades;
          this.loading = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('[Dashboard] Error loading grades:', err);
          this.grades = [];
          this.loading = false;
          this.cdr.detectChanges();
        }
      });

      // Завантажуємо статистику через обраний API
      getStats(this.currentUser.id).subscribe({
        next: (stats) => {
          this.stats = stats;
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('Error loading stats:', err);
          this.stats = null;
          this.cdr.detectChanges();
        }
      });
    } else {
      // Завантажуємо всі оцінки через обраний API
      getGrades().subscribe({
        next: (grades) => {
          console.log('[Dashboard] Loaded all grades for teacher/admin:', grades, 'from', this.apiType.toUpperCase(), 'API');
          this.grades = grades;
          this.loading = false;
          this.cdr.detectChanges();
        },
        error: (err) => {
          console.error('[Dashboard] Error loading grades:', err);
          this.grades = [];
          this.loading = false;
          this.cdr.detectChanges();
        }
      });
    }

    // Завантажуємо студентів для форми
    if (this.currentUser.role === 'teacher' || this.currentUser.role === 'admin') {
      this.usersService.getUsers({ role: 'student' }).subscribe({
        next: (students) => {
          this.students = students;
        },
        error: (err) => {
          console.error('Error loading students:', err);
        }
      });
    }

    // Завантажуємо всіх користувачів для адміна
    if (this.currentUser.role === 'admin') {
      this.usersService.getUsers().subscribe({
        next: (users) => {
          this.allUsers = users;
        },
        error: (err) => {
          console.error('Error loading users:', err);
        }
      });
    }
  }

  onStudentSelect(): void {
    const student = this.students.find(s => s.id === Number(this.newGrade.student_id));
    if (student) {
      this.newGrade.student_name = student.name;
    }
  }

  createGrade(): void {
    if (!this.currentUser) return;

    this.creating = true;
    this.createSuccess = false;
    this.createError = '';

    // Конвертуємо student_id в число
    const gradeData = {
      student_id: Number(this.newGrade.student_id),
      student_name: this.newGrade.student_name,
      subject: this.newGrade.subject,
      grade: Number(this.newGrade.grade),
      teacher_id: this.currentUser.id
    };
    
    const startTime = performance.now();
    
    // Використовуємо обраний API
    const createGrade = this.apiType === 'rest'
      ? this.gradesService.createGradeRest.bind(this.gradesService)
      : this.gradesService.createGradeEvent.bind(this.gradesService);
    
    createGrade(gradeData).subscribe({
      next: (result) => {
        const endTime = performance.now();
        this.createTime = Math.round(endTime - startTime);
        
        console.log('[Dashboard] Grade created successfully via', this.apiType.toUpperCase(), 'API:', result);
        console.log('[Dashboard] Will reload data in 1 second...');
        
        // Очищаємо форму
        this.newGrade = {
          student_id: '',
          subject: '',
          grade: 0,
          teacher_id: this.currentUser!.id,
          student_name: ''
        };
        
        // Встановлюємо статус успіху відразу
        this.creating = false;
        this.createSuccess = true;
        this.cdr.detectChanges(); // Оновлюємо UI
        
        // Даємо трохи часу для збереження в БД через Event-Driven, потім оновлюємо
        setTimeout(() => {
          console.log('[Dashboard] Reloading data now...');
          
          // Автоматично перемикаємось на вкладку "Оцінки" щоб показати результат
          this.switchTab('grades');
        }, 1000);
      },
      error: (err) => {
        console.error('[Dashboard] Error creating grade:', err);
        this.createError = 'Помилка створення оцінки';
        this.creating = false;
      }
    });
  }

  testRest(): void {
    if (!this.students.length) return;

    this.testing = true;
    const testGrade = {
      student_id: Number(this.students[0].id),
      subject: 'Тест REST',
      grade: 85,
      teacher_id: Number(this.currentUser!.id)
    };

    const startTime = performance.now();
    
    this.gradesService.createGradeRest(testGrade).subscribe({
      next: () => {
        const endTime = performance.now();
        this.restTime = Math.round(endTime - startTime);
        this.testing = false;
        this.loadData();
      },
      error: (err) => {
        console.error('Error testing REST:', err);
        this.testing = false;
      }
    });
  }

  testEvent(): void {
    if (!this.students.length) return;

    this.testing = true;
    const testGrade = {
      student_id: Number(this.students[0].id),
      student_name: this.students[0].name,
      subject: 'Тест Event',
      grade: 85,
      teacher_id: Number(this.currentUser!.id)
    };

    const startTime = performance.now();
    
    this.gradesService.createGradeEvent(testGrade).subscribe({
      next: () => {
        const endTime = performance.now();
        this.eventTime = Math.round(endTime - startTime);
        this.testing = false;
        this.loadData();
      },
      error: (err) => {
        console.error('Error testing event:', err);
        this.testing = false;
      }
    });
  }

  onApiTypeChange(): void {
    console.log('[Dashboard] API type changed to:', this.apiType);
    this.loadData();
  }

  switchTab(tab: string): void {
    console.log('[Dashboard] Switching to tab:', tab);
    this.activeTab = tab;
    
    if (tab === 'create') {
      this.creating = false;
      this.createSuccess = false;
      this.createError = '';
      this.createTime = 0;
      this.cdr.detectChanges(); // Примусово оновлюємо UI
    }
    
    if (tab === 'grades') {
      this.loadData();
    }
  }

  getRoleLabel(role: string | undefined): string {
    const labels: any = {
      student: 'Студент',
      teacher: 'Викладач',
      admin: 'Адміністратор'
    };
    return labels[role || ''] || role;
  }

  formatDate(date: string): string {
    return new Date(date).toLocaleDateString('uk-UA');
  }

  logout(): void {
    this.authService.logout();
    this.router.navigate(['/login']);
  }
}
